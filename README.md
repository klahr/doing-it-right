# Doing It Right

A single-player technical diving simulator that runs in your terminal.
Pick a mission, plan the dive, execute it in real time, and debrief the results.

![Diving view](screenshot.png)

## Install

Requires [Go 1.25+](https://go.dev/dl/).

```sh
make build
./bin/dir
```

Or with Docker:

```sh
docker build -t doing-it-right .
docker run -it -v ~/.doing-it-right:/root/.doing-it-right doing-it-right
```

## How to Play

1. **Connect** -- Enter your name and select a mission.
2. **Plan** -- Choose your depth, bottom time, gradient factors, gas mixes, and gear. Lock the plan when you're ready.
3. **Dive** -- Control your buoyancy in real time. Inflate or deflate your wing, control your breathing, switch gas, deploy a DSMB, or abort if things go wrong.
4. **Debrief** -- See your dive profile, any violations, and your grade (A--F). Your best grade is saved for each mission.

## Missions

12 missions progressing from beginner to advanced technical diving:

| # | Name | Depth | Rating |
|---|------|-------|--------|
| 1 | First Breath | 6 m | OW |
| 2 | The Shallows | 12 m | OW |
| 3 | Reef Cruise | 18 m | OW |
| 4 | The Wall | 24 m | AOW |
| 5 | Deep Air | 30 m | AOW |
| 6 | Narcosis | 36 m | Deep |
| 7 | First Nitrox | 30 m | AOW |
| 8 | Deco Obligation | 50 m | Tech |
| 9 | Trimix Intro | 60 m | Tech |
| 10 | Deep Trimix | 72 m | Tech |
| 11 | Heavy Deco | 85 m | Tech |
| 12 | The Hundred | 100 m | Tech |

Complete a mission to unlock the next one. There is also a free dive mode with no target.

## What's Simulated

There is no automatic depth hold -- you are free-flying. Manage your buoyancy or the dive manages you.

- **Decompression** -- Buhlmann ZHL-16C with configurable gradient factors. The HUD shows your ceiling, no-deco limit, and time to surface.
- **Buoyancy** -- Wing inflation, suit compression, lung volume, and drag all affect your depth. Breathe in to rise, breathe out to sink.
- **Gas** -- PPO2, consumption at depth, cylinder pressure, and gas switching. Plan your mixes or you'll run out.
- **Physiology** -- Oxygen toxicity (CNS clock), nitrogen narcosis, thermal stress, fatigue, and stress. Push too hard and things spiral.
- **Grading** -- A through F. Ceiling breaches, fast ascents, high PPO2, skipped safety stops, and other violations bring your grade down.

## License

[GPL-3.0](LICENSE)
