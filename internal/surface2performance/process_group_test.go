package surface2performance

import "testing"

func TestProcessGroupTrackerKeepsCPUMonotonicWhenMemberRSSReadIsTransient(t *testing.T) {
	tracker := processGroupTracker{last: make(map[processTickIdentity]processTicks)}
	root := processTickIdentity{pid: 100, startTime: 1}
	child := processTickIdentity{pid: 101, startTime: 2}
	first := []processGroupObservation{
		{identity: root, user: 10, system: 1, rss: 4096, rssOK: true},
		{identity: child, user: 20, system: 2, rss: 8192, rssOK: true},
	}
	_, _, firstUser, firstSystem, count, ok := tracker.accumulateObservations(100, first)
	if !ok || count != 2 || firstUser != 30 || firstSystem != 3 {
		t.Fatalf("first process-group sample = user:%d system:%d count:%d ok:%v", firstUser, firstSystem, count, ok)
	}
	second := []processGroupObservation{
		{identity: root, user: 11, system: 1, rss: 4096, rssOK: true},
		{identity: child, user: 21, system: 3, rssOK: false},
	}
	_, _, secondUser, secondSystem, count, ok := tracker.accumulateObservations(100, second)
	if !ok || count != 1 || secondUser != 32 || secondSystem != 4 || secondUser < firstUser || secondSystem < firstSystem {
		t.Fatalf("transient-RSS process-group sample = user:%d system:%d count:%d ok:%v", secondUser, secondSystem, count, ok)
	}
	third := []processGroupObservation{
		{identity: root, user: 12, system: 1, rss: 4096, rssOK: true},
	}
	_, _, thirdUser, thirdSystem, count, ok := tracker.accumulateObservations(100, third)
	if !ok || count != 1 || thirdUser != 33 || thirdSystem != 4 || thirdUser < secondUser || thirdSystem < secondSystem {
		t.Fatalf("retired-child process-group sample = user:%d system:%d count:%d ok:%v", thirdUser, thirdSystem, count, ok)
	}
}
