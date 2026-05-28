.PHONY: build clean dist

PLUGIN_NAME := oido-erpnext
BINARY := $(PLUGIN_NAME)-mcp
DIST_DIR := dist

build:
	@echo "Building $(PLUGIN_NAME) MCP server..."
	CGO_ENABLED=0 go build -o $(BINARY) .
	@echo "✓ Built: $(BINARY)"
	@ls -lh $(BINARY)

dist: build
	@mkdir -p $(DIST_DIR)
	@echo "Packaging $(PLUGIN_NAME).zip..."
	@cp oido-extension.json OIDO.md $(BINARY) $(DIST_DIR)/
	@mkdir -p $(DIST_DIR)/commands
	@cp -r commands/* $(DIST_DIR)/commands/ 2>/dev/null || true
	@cd $(DIST_DIR) && zip -r ../$(PLUGIN_NAME).zip .
	@echo "✓ Packaged: $(PLUGIN_NAME).zip"
	@ls -lh $(PLUGIN_NAME).zip
	@echo ""
	@echo "Next steps:"
	@echo "  1. Upload $(PLUGIN_NAME).zip via Plugins UI"
	@echo "  2. Set ERPNEXT_URL, ERPNEXT_API_KEY, ERPNEXT_API_SECRET in extension settings"

clean:
	rm -f $(BINARY)
	rm -rf $(DIST_DIR)
	rm -f $(PLUGIN_NAME).zip
