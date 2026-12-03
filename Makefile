.PHONY: check build test lint run clean landing landing-icons app-icons landing-browser demo demo-browser footprint-build footprint-test

REPO_SLUG := tanzir71/beacon

check:
	go run ./scripts/gate.go check

build:
	go run ./scripts/gate.go build

test:
	go run ./scripts/gate.go test

lint:
	go run ./scripts/gate.go lint

run:
	go run ./scripts/gate.go run

clean:
	go clean ./...

landing:
	go run ./scripts/landing

landing-icons:
	node scripts/landing/favicon.cjs
	go run ./scripts/landing

app-icons:
	node scripts/appicons/generate.cjs

landing-browser:
	node scripts/landing/language.browser.cjs
	node scripts/landing/downloads.browser.cjs

demo:
	go run ./scripts/demo

demo-browser:
	node scripts/demo/browser.cjs

footprint-build:
	node scripts/footprint/build.cjs

footprint-test:
	node --test scripts/footprint/measure.test.cjs
