target := $(shell go list -f "{{.Target}}" .)
exe := $(shell go env GOEXE)
dev_target := $(target:usemine$(exe)=usemine-dev$(exe))

.PHONY: dev
dev:
ifeq ($(dev_target),$(target))
	$(error Could not determine the development binary path)
endif
	go build -o "$(dev_target)" .

.PHONY: snapshot
snapshot:
	goreleaser release --snapshot --clean

# GNU Make treats the version as a second goal. Only consume it for release.
ifeq ($(firstword $(MAKECMDGOALS)),release)
ifneq ($(words $(MAKECMDGOALS)),2)
$(error Usage: make release 0.1.0)
endif
release_version := $(word 2,$(MAKECMDGOALS))
ifeq ($(filter 0% 1% 2% 3% 4% 5% 6% 7% 8% 9%,$(release_version)),)
$(error Usage: make release 0.1.0)
endif
.PHONY: $(release_version)
$(release_version): ; @:
endif

.PHONY: release
release: export USEMINE_VERSION := $(release_version)
release:
	@sh scripts/release.sh
