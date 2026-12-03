#!/usr/bin/env python3
"""Keep Kotlin domain code independent of application and infrastructure packages."""
from pathlib import Path
import re
import sys

root = Path(__file__).resolve().parents[1]
domain = root / "core/src/main/kotlin/io/github/cdsap/daemonitor/domain"
violations = []
for source in sorted(domain.rglob("*.kt")):
    for line_number, line in enumerate(source.read_text().splitlines(), 1):
        match = re.match(r"\s*import\s+(io\.github\.cdsap\.daemonitor\.[\w.*]+)", line)
        if match and not match[1].startswith("io.github.cdsap.daemonitor.domain."):
            violations.append(f"{source.relative_to(root)}:{line_number}: forbidden domain dependency {match[1]}")
if violations:
    print("\n".join(violations), file=sys.stderr)
    sys.exit(1)
print("Kotlin domain dependency boundaries passed")
