package common

// GroupMonitoringHook records one finished relay attempt for group monitoring.
// interruptedAfterOutput marks a success that was a stream interrupted after
// content reached the client and settled for the delivered part (eflow): it
// still counts as a success and is also counted on its own.
var GroupMonitoringHook func(group string, channelId int, isSuccess bool, promptTokens, cacheTokens, useTimeMs, frtMs int, modelName string, statusCode int, content string, interruptedAfterOutput bool)

// LogOtherStreamInterruptedAfterOutput is the consume-log "other" key set on a
// stream interrupted after output and settled for the delivered part.
const LogOtherStreamInterruptedAfterOutput = "stream_interrupted_after_output"
