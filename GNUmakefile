default: testacc

# Keep these in step with .github/workflows/test.yml. The docs that
# go generate writes depend on the Terraform version.
GOLANGCI_LINT_VERSION := v2.10.1
TERRAFORM_VERSION := 1.8.0-alpha20240216
TERRAFORM_DIR := bin/terraform-$(TERRAFORM_VERSION)
GOLANGCI_LINT_DIR := bin/golangci-lint-$(GOLANGCI_LINT_VERSION)
GOLANGCI_LINT_RELEASE = golangci-lint-$(GOLANGCI_LINT_VERSION:v%=%)-$(shell go env GOOS)-$(shell go env GOARCH)
GOLANGCI_LINT_URL := https://github.com/golangci/golangci-lint/releases/download/$(GOLANGCI_LINT_VERSION)

# Run acceptance tests
.PHONY: testacc
testacc:
	TF_ACC=1 go test ./... -v $(TESTARGS) -timeout 120m

# Run the lint and codegen checks CI runs
.PHONY: check
check: lint generate-check

.PHONY: lint
lint: $(GOLANGCI_LINT_DIR)/golangci-lint
	$(GOLANGCI_LINT_DIR)/golangci-lint run

# The prebuilt release binary, like CI's golangci-lint-action uses
$(GOLANGCI_LINT_DIR)/golangci-lint:
	mkdir -p $(GOLANGCI_LINT_DIR)
	cd $(GOLANGCI_LINT_DIR) && \
	curl -sSfLO $(GOLANGCI_LINT_URL)/$(GOLANGCI_LINT_RELEASE).tar.gz && \
	curl -sSfL $(GOLANGCI_LINT_URL)/golangci-lint-$(GOLANGCI_LINT_VERSION:v%=%)-checksums.txt | \
		grep " $(GOLANGCI_LINT_RELEASE).tar.gz$$" | shasum -a 256 -c - && \
	tar -xzf $(GOLANGCI_LINT_RELEASE).tar.gz --strip-components 1 $(GOLANGCI_LINT_RELEASE)/golangci-lint && \
	rm $(GOLANGCI_LINT_RELEASE).tar.gz

# Like the CI "generate" job: runs go generate on a clean checkout of HEAD,
# so uncommitted changes neither hide nor cause a failure.
.PHONY: generate-check
generate-check: $(TERRAFORM_DIR)/terraform
	@dir="$$(mktemp -d)"; \
	git worktree add --quiet --detach "$$dir" HEAD || { rmdir "$$dir"; exit 1; }; \
	trap 'git worktree remove --force "$$dir"' EXIT; \
	trap 'exit 1' INT TERM; \
	cd "$$dir" || exit 1; \
	PATH="$(CURDIR)/$(TERRAFORM_DIR):$$PATH" go generate ./... || exit 1; \
	if ! git diff --compact-summary --exit-code; then \
		echo "go generate changes committed files. Run it and commit the result."; \
		exit 1; \
	fi

$(TERRAFORM_DIR)/terraform:
	mkdir -p $(TERRAFORM_DIR)
	go run github.com/hashicorp/hc-install/cmd/hc-install@v0.9.4 install -version $(TERRAFORM_VERSION) -path $(TERRAFORM_DIR) terraform

# Opt in to running `make check` before every git push
.PHONY: install-hooks
install-hooks:
	git config core.hooksPath .githooks
