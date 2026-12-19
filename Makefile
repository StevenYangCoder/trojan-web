.PHONY: frontend build backend test clean

frontend:
	npm --prefix frontend ci --ignore-scripts
	npm --prefix frontend run build:embedded

build: frontend
	mkdir -p build
	go build -tags webui -o build/trojan .

backend: frontend
	mkdir -p build
	go build -tags privateui -o build/trojan-api .

test:
	go test ./...
	npm --prefix frontend test

clean:
	rm -rf build frontend/dist frontend/private-dist web/templates
