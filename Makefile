.PHONY: build test vet run web check-web agent agent-windows package-windows package-rpm package-server checksums

build: web
	go build -trimpath -o bin/sld-network ./cmd/sld-network

web:
	cd web && npm ci && npm run build

test:
	go test ./...

vet:
	go vet ./...

check-web:
	cd web && npm run check

run:
	go run ./cmd/sld-network

agent:
	go build -trimpath -o bin/sld-agent ./cmd/sld-agent

agent-windows:
	GOOS=windows GOARCH=amd64 go build -trimpath -o bin/sld-agent.exe ./cmd/sld-agent

package-windows: agent-windows
	VERSION=1.1.0 ./packaging/windows/build.sh

package-rpm: agent
	VERSION=1.1.0 ./packaging/rpm/build.sh

package-server: web
	VERSION=1.1.0 ./packaging/server/build.sh

checksums:
	./packaging/checksums.sh
