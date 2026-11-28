## What does this change?

## Checklist
- [ ] Keeps the download-only invariants in `AGENTS.md` rule 5 (never upload, fail closed, leave the swarm, nothing bypasses the VPN, only Go touches the network)
- [ ] No real downloads, torrent names, magnet links, info hashes or IP addresses anywhere
- [ ] New dependencies are pure Go, justified and GPL-3.0-compatible
- [ ] Tests written first for new logic and bug fixes; Go checks pass
- [ ] Local seeder test run if wire, trackers, networking or the fork changed
- [ ] Knowledge base, decisions and CHANGELOG updated if behaviour or architecture changed
