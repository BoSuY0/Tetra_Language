package parallelrt

type ActorShutdownPolicy string

const (
	ActorShutdownPolicyDrainPending ActorShutdownPolicy = "drain_pending"
)

type ActorShutdownCleanupAction struct {
	Kind      string
	OwnerPath string
	Source    string
	Order     int
}

type ActorShutdownReport struct {
	ActorID string
	Policy  ActorShutdownPolicy
	Actions []ActorShutdownCleanupAction
	Mailbox ActorMailboxDrainReport
	Regions ActorOwnedRegionDrainReport
}

func ShutdownActorResources(
	actor string,
	mailbox *TypedMailbox,
	scheduler *SchedulerModel,
	policy ActorShutdownPolicy,
) ActorShutdownReport {
	actorID := actorIDFromName(actor)
	if policy == "" {
		policy = ActorShutdownPolicyDrainPending
	}
	report := ActorShutdownReport{ActorID: actorID, Policy: policy}
	nextOrder := 0
	if mailbox != nil {
		report.Actions = append(report.Actions, ActorShutdownCleanupAction{
			Kind:      "mailbox_drain",
			OwnerPath: actorID + ".mailbox",
			Source:    "shutdown",
			Order:     nextOrder,
		})
		nextOrder++
		report.Mailbox = mailbox.Drain(string(policy))
	}
	if scheduler != nil {
		report.Actions = append(report.Actions, ActorShutdownCleanupAction{
			Kind:      "owned_region_drain",
			OwnerPath: actorID + ".regions",
			Source:    "shutdown",
			Order:     nextOrder,
		})
		report.Regions = scheduler.DrainActorOwnedRegions(actorID, "shutdown")
	}
	return report
}
