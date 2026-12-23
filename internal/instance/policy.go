package instance

type action string

const (
	noAction action = ""
	start    action = "start"
	stop     action = "stop"
)

func decide(server Server, workingTime bool) action {
	if server.TaskState != "" {
		return noAction
	}
	switch {
	case workingTime && server.Status == StatusShutoff:
		return start
	case !workingTime && server.Status == StatusActive:
		return stop
	default:
		return noAction
	}
}
