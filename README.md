# ezy-shield

AI-powered security agent that analyzes web server logs using LLMs to detect attacks and progressively block malicious IPs — no manual rules needed.

## Overview

ezy-shield is a lightweight security agent that uses Large Language Models to analyze nginx/Apache logs, identify attack patterns, and automatically block malicious actors with progressive escalation. Designed for small teams and solo devops who don't have a SOC but need intelligent protection beyond static regex rules.

## Features (planned)

- LLM-based log analysis (OpenAI, Claude, Ollama)
- Progressive IP blocking (temporary → permanent)
- YAML configuration
- Multi-server support
- Evidence reports for permanent blocks
- Geolocation tracking

## Requirements

- Linux server with nginx or Apache
- Bash 4+
- LLM API access (or local model via Ollama)

## License

MIT

## Contributing

Work is done via feature branches with pull requests into `dev`. See branch workflow below.

### Branch Workflow

```
feature/* → PR (merge commit) → dev → main
```
