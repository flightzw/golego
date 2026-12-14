MODULES := aip/lite aip/standard scalar component/gorm component/kratos

.PHONY: test test-race lint check

test:
	@set -e; for m in $(MODULES); do \
		echo "==> test $$m"; \
		GOWORK=off go -C $$m test ./...; \
	done

test-race:
	@set -e; for m in $(MODULES); do \
		echo "==> test -race $$m"; \
		GOWORK=off go -C $$m test -race ./...; \
	done

lint:
	@set -e; for m in $(MODULES); do \
		echo "==> lint $$m"; \
		(cd $$m && GOWORK=off golangci-lint run -c $(CURDIR)/.golangci.yaml ./...); \
	done

check: test lint
