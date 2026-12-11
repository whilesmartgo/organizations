.PHONY: test

test:
	@set -eu; export COMPOSE_PROJECT_NAME="organizations-test-$$$$"; \
	trap 'docker compose down --volumes' EXIT; \
	docker compose run --rm -T tests
