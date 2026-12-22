package instance

type action string

const (
	noAction action = ""
	start    action = "start"
	stop     action = "stop"
)

func decide(server Server, workday bool) action {
	if server.TaskState != "" {
		return noAction
	}
	switch {
	case workday && server.Status == StatusShutoff:
		return start
	case !workday && server.Status == StatusActive:
		return stop
	default:
		return noAction
	}
}
