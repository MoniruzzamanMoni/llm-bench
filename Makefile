.PHONY: build run test dev demo report clean

build:
	go build -o llm-bench ./cmd/llm-bench

run: build
	./llm-bench

# dashboard served from web/ so edits show on reload
dev: build
	./llm-bench serve -web web

# the dashboard with the example results
demo: build
	./llm-bench serve -results examples/results

report: build
	./llm-bench report -o llm-bench-report.html

test:
	go vet ./...
	go test ./...

clean:
	rm -f llm-bench llm-bench-report.html
