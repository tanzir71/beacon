package reach

import "time"

// Merge classifies independent live observation owners from their original
// evidence. It never merges labels or renews a recorded answer's age. Expired or
// stopped owner snapshots cannot restore coverage or a positive classification.
func Merge(now time.Time, snapshots ...Snapshot) Snapshot {
	var coverage Coverage
	var observations []Observation
	until := now.Add(FreshFor).Unix()
	for _, snapshot := range snapshots {
		if snapshot.ObservedAt <= 0 || snapshot.ObservedAt > now.Add(clockSkew).Unix() || snapshot.ValidUntil <= now.Unix() || snapshot.ValidUntil < snapshot.ObservedAt || now.Unix()-snapshot.ObservedAt >= int64(FreshFor/time.Second) {
			continue
		}
		coverage.LAN = coverage.LAN || snapshot.Coverage.LAN
		coverage.Contacts = coverage.Contacts || snapshot.Coverage.Contacts
		coverage.Lighthouses = coverage.Lighthouses || snapshot.Coverage.Lighthouses
		coverage.Internet = coverage.Internet || snapshot.Coverage.Internet
		until = min(until, snapshot.ValidUntil)
		for _, evidence := range snapshot.Evidence {
			observation := Observation{Target: evidence.Target, Source: evidence.Source, Scope: evidence.Scope, Transport: evidence.Transport, Answered: evidence.Answered, At: time.Unix(evidence.At, 0)}
			if snapshot.Coverage.accepts(observation) {
				observations = append(observations, observation)
			}
		}
	}
	result := Infer(now, coverage, observations)
	result.ValidUntil = min(result.ValidUntil, until)
	return result
}
