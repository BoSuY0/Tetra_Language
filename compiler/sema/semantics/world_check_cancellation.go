package semantics

func (opt CheckOptions) cancellation() error {
	if opt.Context != nil {
		return opt.Context.Err()
	}
	return nil
}
