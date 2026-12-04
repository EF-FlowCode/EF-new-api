"""Resolve repository tools independently of the caller's working directory."""
from pathlib import Path
import sys

REPOSITORY_ROOT = Path(__file__).resolve().parents[3]
RELEASE_SCRIPTS = REPOSITORY_ROOT / 'scripts/release'
UI_CHECKS = REPOSITORY_ROOT / 'scripts/checks/ui'
FIXTURES = REPOSITORY_ROOT / 'scripts/checks/fixtures'

# File-based checks are also imported by the release test suite. Keep the
# production scripts together while making their modules available in either mode.
sys.path.insert(0, str(RELEASE_SCRIPTS))
