package compiler

// A selection probe may read authenticated cache objects, but it must not
// publish new ones. Otherwise it warms the requested build before that build
// records its cold-cache and changed-source evidence. Selected builds and
// both forced lanes keep their existing cache construction and validation.
func privateProbeSkipsCachePublicationV9(private []bool) bool {
	return len(private) != 0 && private[0]
}
