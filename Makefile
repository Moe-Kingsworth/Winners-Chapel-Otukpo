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

build:
	npm ci
	npm run build
	python3 scripts/verify_dist.py

vet:
	go vet ./...

fmt:
	gofmt -w api cmd internal migrations vercelapi

check:
	test -z "$$(gofmt -l api cmd internal migrations vercelapi)" || (gofmt -l api cmd internal migrations vercelapi; exit 1)
	go vet ./...
