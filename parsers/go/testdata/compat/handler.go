package compat

func Handle(ok bool) string {
	if ok {
		service()
	} else {
		return "missing"
	}
	return "ready"
}

func service() {}
