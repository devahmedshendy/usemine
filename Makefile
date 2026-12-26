target := $(shell go list -f "{{.Target}}" .)
exe := $(shell go env GOEXE)
dev_target := $(target:usemine$(exe)=usemine-dev$(exe))

.PHONY: dev
dev:
ifeq ($(dev_target),$(target))
	$(error Could not determine the development binary path)
endif
	go build -o "$(dev_target)" .
