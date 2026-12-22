#!/bin/sh
# Shared path guard for mhxy Git hooks. Keep this file LF-only.
# Returns 0 when a path must not be committed or pushed, 1 otherwise.

is_forbidden_path() {
    _guard_path="$1"
    _guard_lower=$(printf '%s' "$_guard_path" | tr '[:upper:]' '[:lower:]')

    # Build and packaging output directories.
    case "$_guard_lower" in
        bin/*|*/bin/*|dist/*|*/dist/*|release/*|*/release/*)
            return 0
            ;;
    esac

    # Executables, installers, libraries and packaged archives.
    case "$_guard_lower" in
        *.exe|*.msi|*.msix|*.appx|*.appxbundle|*.dmg|*.pkg|*.deb|*.rpm|*.appimage|\
        *.zip|*.7z|*.tar.gz|*.tgz|*.dll|*.so|*.dylib|*.syso|*.app|*.app/*)
            return 0
            ;;
    esac

    # Local runtime configuration and secrets. The example template is allowed.
    case "$_guard_lower" in
        config.example.yaml|*/config.example.yaml)
            return 1
            ;;
        config.yaml|*/config.yaml|config.*.yaml|*/config.*.yaml|config.embedded.local.go|*/config.embedded.local.go|.env|*/.env|.env.*|*/.env.*)
            return 0
            ;;
    esac

    return 1
}
