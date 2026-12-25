//go:build windows

package labio

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
)

const (
	winOCRIdleTimeout    = 2 * time.Minute
	winOCRCreateNoWindow = 0x08000000
	winOCROKPrefix       = "ASTEROCR_OK:"
	winOCRErrPrefix      = "ASTEROCR_ERR:"
)

// winOCRWorkerScript runs inside a hidden persistent powershell.exe process.
// All requests (image paths) and responses (JSON) are UTF-8 Base64 framed to
// remain 100% immune to CP936/GBK console codepages, spaces, CJK paths, and
// scientific symbols (° / μ).
const winOCRWorkerScript = `
$ErrorActionPreference = 'Stop'
[Console]::InputEncoding = [System.Text.Encoding]::UTF8
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

Add-Type -AssemblyName System.Runtime.WindowsRuntime
$null = [Windows.Storage.StorageFile, Windows.Storage, ContentType=WindowsRuntime]
$null = [Windows.Storage.Streams.IRandomAccessStream, Windows.Storage.Streams, ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapDecoder, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.SoftwareBitmap, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapPixelFormat, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapAlphaMode, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
$null = [Windows.Media.Ocr.OcrEngine, Windows.Foundation, ContentType=WindowsRuntime]
$null = [Windows.Media.Ocr.OcrResult, Windows.Foundation, ContentType=WindowsRuntime]

$asTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
    $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`" + `1'
})[0]

function Await-WinRT($WinRtTask, $ResultType) {
    $netTask = $asTaskGeneric.MakeGenericMethod($ResultType).Invoke($null, @($WinRtTask))
    $netTask.Wait(-1) | Out-Null
    return $netTask.Result
}

function Write-Frame($prefix, $text) {
    $b64 = [Convert]::ToBase64String([System.Text.Encoding]::UTF8.GetBytes($text))
    [Console]::Out.WriteLine($prefix + $b64)
    [Console]::Out.Flush()
}

$engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages()
if ($null -eq $engine) {
    $langs = [Windows.Media.Ocr.OcrEngine]::AvailableRecognizerLanguages
    if ($langs -and $langs.Count -gt 0) {
        $engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromLanguage($langs[0])
    }
}
$engineLang = ''
if ($null -ne $engine -and $null -ne $engine.RecognizerLanguage) {
    $engineLang = [string]$engine.RecognizerLanguage.LanguageTag
}

while ($true) {
    $req = [Console]::In.ReadLine()
    if ($null -eq $req -or $req -eq 'QUIT') {
        break
    }
    if ($req -eq 'PING') {
        Write-Frame 'ASTEROCR_OK:' $engineLang
        continue
    }
    if ($null -eq $engine) {
        Write-Frame 'ASTEROCR_ERR:' 'no Windows.Media.Ocr recognizer language installed'
        continue
    }
    $stream = $null
    $bitmap = $null
    try {
        $imgPath = [System.Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($req))
        $file = Await-WinRT ([Windows.Storage.StorageFile]::GetFileFromPathAsync($imgPath)) ([Windows.Storage.StorageFile])
        $stream = Await-WinRT ($file.OpenAsync([Windows.Storage.FileAccessMode]::Read)) ([Windows.Storage.Streams.IRandomAccessStream])
        $decoder = Await-WinRT ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
        $rawBmp = Await-WinRT ($decoder.GetSoftwareBitmapAsync()) ([Windows.Graphics.Imaging.SoftwareBitmap])
        $bitmap = [Windows.Graphics.Imaging.SoftwareBitmap]::Convert(
            $rawBmp,
            [Windows.Graphics.Imaging.BitmapPixelFormat]::Bgra8,
            [Windows.Graphics.Imaging.BitmapAlphaMode]::Premultiplied
        )
        $result = Await-WinRT ($engine.RecognizeAsync($bitmap)) ([Windows.Media.Ocr.OcrResult])

        $words = New-Object System.Collections.Generic.List[object]
        $rawLines = New-Object System.Collections.Generic.List[string]
        foreach ($ln in $result.Lines) {
            if ($ln.Text) {
                $rawLines.Add([string]$ln.Text)
            }
            foreach ($w in $ln.Words) {
                $r = $w.BoundingRect
                $words.Add([pscustomobject]@{
                    text = [string]$w.Text
                    x    = [double]$r.X
                    y    = [double]$r.Y
                    w    = [double]$r.Width
                    h    = [double]$r.Height
                })
            }
        }
        $payload = [pscustomobject]@{
            engineLang = $engineLang
            rawText    = ($rawLines -join "` + "`n" + `")
            words      = $words
        }
        $json = $payload | ConvertTo-Json -Compress -Depth 4
        Write-Frame 'ASTEROCR_OK:' $json
    } catch {
        Write-Frame 'ASTEROCR_ERR:' $_.Exception.Message
    } finally {
        if ($null -ne $bitmap) { $bitmap.Dispose() }
        if ($null -ne $stream) { $stream.Dispose() }
    }
}
`

type winOCRWorker struct {
	mu        sync.Mutex
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	stdout    *bufio.Reader
	idleTimer *time.Timer
	gen       uint64
}

var globalWinOCR winOCRWorker

type winOCRPayload struct {
	EngineLang string    `json:"engineLang"`
	RawText    string    `json:"rawText"`
	Words      []OCRWord `json:"words"`
}

func encodePSCommand(script string) string {
	u16 := utf16.Encode([]rune(script))
	raw := make([]byte, len(u16)*2)
	for i, c := range u16 {
		raw[i*2] = byte(c)
		raw[i*2+1] = byte(c >> 8)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func (w *winOCRWorker) stopLocked() {
	if w.idleTimer != nil {
		w.idleTimer.Stop()
		w.idleTimer = nil
	}
	if w.stdin != nil {
		_, _ = io.WriteString(w.stdin, "QUIT\n")
		_ = w.stdin.Close()
		w.stdin = nil
	}
	if w.cmd != nil {
		if w.cmd.Process != nil {
			_ = w.cmd.Process.Kill()
		}
		_ = w.cmd.Wait()
		w.cmd = nil
	}
	w.stdout = nil
	w.gen++
}

func (w *winOCRWorker) resetIdleTimerLocked() {
	if w.idleTimer != nil {
		w.idleTimer.Stop()
	}
	gen := w.gen
	w.idleTimer = time.AfterFunc(winOCRIdleTimeout, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.gen == gen && w.cmd != nil {
			w.stopLocked()
		}
	})
}

func (w *winOCRWorker) ensureStartedLocked() error {
	if w.cmd != nil && w.stdin != nil && w.stdout != nil {
		return nil
	}
	psExe, err := exec.LookPath("powershell.exe")
	if err != nil {
		return fmt.Errorf("%w: powershell.exe not found", ErrNativeOCRUnavailable)
	}
	cmd := exec.Command(psExe,
		"-NoProfile",
		"-NonInteractive",
		"-WindowStyle", "Hidden",
		"-EncodedCommand", encodePSCommand(winOCRWorkerScript),
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: winOCRCreateNoWindow,
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("labio: ocr worker stdin pipe: %w", err)
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return fmt.Errorf("labio: ocr worker stdout pipe: %w", err)
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdoutPipe.Close()
		return fmt.Errorf("labio: start powershell ocr worker: %w", err)
	}
	w.cmd = cmd
	w.stdin = stdin
	w.stdout = bufio.NewReaderSize(stdoutPipe, 64*1024)
	w.gen++
	w.resetIdleTimerLocked()
	return nil
}

type winOCRLineResult struct {
	line string
	err  error
}

func (w *winOCRWorker) exchangeLocked(ctx context.Context, reqLine string) (string, error) {
	if err := w.ensureStartedLocked(); err != nil {
		return "", err
	}
	if _, err := io.WriteString(w.stdin, reqLine+"\n"); err != nil {
		w.stopLocked()
		return "", fmt.Errorf("labio: ocr worker write: %w", err)
	}

	resCh := make(chan winOCRLineResult, 1)
	r := w.stdout
	go func() {
		ln, err := r.ReadString('\n')
		resCh <- winOCRLineResult{line: strings.TrimSpace(ln), err: err}
	}()

	select {
	case <-ctx.Done():
		w.stopLocked()
		return "", ctx.Err()
	case res := <-resCh:
		if res.err != nil {
			w.stopLocked()
			return "", fmt.Errorf("labio: ocr worker read: %w", res.err)
		}
		w.resetIdleTimerLocked()
		return res.line, nil
	}
}

func decodeWinOCRFrame(frame string) (ok bool, body string, err error) {
	switch {
	case strings.HasPrefix(frame, winOCROKPrefix):
		raw, dErr := base64.StdEncoding.DecodeString(strings.TrimPrefix(frame, winOCROKPrefix))
		if dErr != nil {
			return false, "", fmt.Errorf("labio: decode ocr response: %w", dErr)
		}
		return true, string(raw), nil
	case strings.HasPrefix(frame, winOCRErrPrefix):
		raw, dErr := base64.StdEncoding.DecodeString(strings.TrimPrefix(frame, winOCRErrPrefix))
		if dErr != nil {
			return false, "", fmt.Errorf("labio: decode ocr error: %w", dErr)
		}
		return false, string(raw), nil
	default:
		return false, "", fmt.Errorf("labio: unexpected ocr worker frame: %q", frame)
	}
}

func nativeOCRPlatform(ctx context.Context, absImagePath string) (*OCRDocument, error) {
	start := time.Now()
	req := base64.StdEncoding.EncodeToString([]byte(absImagePath))

	globalWinOCR.mu.Lock()
	frame, err := globalWinOCR.exchangeLocked(ctx, req)
	if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, ErrNativeOCRUnavailable) {
		// One transparent restart in case the idle/cached PowerShell process died externally.
		frame, err = globalWinOCR.exchangeLocked(ctx, req)
	}
	globalWinOCR.mu.Unlock()
	if err != nil {
		return nil, err
	}

	ok, body, err := decodeWinOCRFrame(frame)
	if err != nil {
		return nil, err
	}
	if !ok {
		if strings.Contains(strings.ToLower(body), "no windows.media.ocr recognizer language") {
			return nil, fmt.Errorf("%w: %s", ErrNativeOCRUnavailable, body)
		}
		return nil, fmt.Errorf("labio: windows ocr failed: %s", body)
	}

	var payload winOCRPayload
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		return nil, fmt.Errorf("labio: unmarshal ocr json: %w", err)
	}

	lines := ClusterWordsToLines(payload.Words)
	return &OCRDocument{
		Lines:      lines,
		EngineLang: payload.EngineLang,
		ElapsedMs:  time.Since(start).Milliseconds(),
		RawText:    payload.RawText,
	}, nil
}

// CloseNativeOCRWorker shuts down the warm Windows PowerShell OCR worker if running.
func CloseNativeOCRWorker() {
	globalWinOCR.mu.Lock()
	defer globalWinOCR.mu.Unlock()
	globalWinOCR.stopLocked()
}
