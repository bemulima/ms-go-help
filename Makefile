.DEFAULT_GOAL := help
SEED_FILE ?= db/seeds/prod/help-capabilities.v1.json
HELP_CONTAINER ?= learning-workspace-local-help-1
HELP_LOCALE ?= ru
export SEED_FILE HELP_CONTAINER HELP_LOCALE
targets := seed seed-validate seed-import seed-publish seed-status capabilities-check capabilities-preview
.PHONY: help $(targets) seed-test
help:
	@echo "$(targets) seed-test"
seed:
	@sh scripts/seed-local.sh
$(filter-out seed,$(targets)):
	@python3 -B scripts/help_seed.py $@
seed-test:
	@python3 -B -m unittest discover -s scripts -p 'test_help_seed.py'
