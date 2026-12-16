package astercmd

import corecmd "github.com/LLLin000/AsterCore/astercmd"

// Operation is one atomic semantic command invocation inside a BatchRequest.
type Operation = corecmd.Operation

// BatchRequest executes one or more Operations atomically against an AsterML document.
type BatchRequest = corecmd.BatchRequest

// CommandError is a structured, machine-readable error for both UI banners and Agents.
type CommandError = corecmd.CommandError

// BatchResult reports the outcome of a Preview or Execute call.
type BatchResult = corecmd.BatchResult

// DocumentHash computes a deterministic SHA-256 ETag over normalized `\n` document text.
var DocumentHash = corecmd.DocumentHash

// ExecuteBatch runs req atomically on source in memory and returns BatchResult.
var ExecuteBatch = corecmd.ExecuteBatch

// ExecuteBatchOnFile reads absPath, enforces optimistic concurrency + ModeLab + idempotency
// journal, and atomically writes the updated document on success.
var ExecuteBatchOnFile = corecmd.ExecuteBatchOnFile
