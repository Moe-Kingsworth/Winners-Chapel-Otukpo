.PHONY: run migrate test vet fmt check

run:
	go run ./cmd/server

migrate:
	go run ./cmd/migrate

test:
	go test ./...
	python3 -m pytest -q tests/python
	python3 scripts/validate_site.py
	node --check web/app.js
	node --check admin/admin.js

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal migrations

check:
	test -z "$$(gofmt -l cmd internal migrations)" || (gofmt -l cmd internal migrations; exit 1)
	go vet ./...
