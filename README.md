# OLLIN

The Earth, in motion, in your terminal.

![OLLIN banner](res/art/banner/ollin_banner.png)

## About

OLLIN is a living globe that runs in your terminal. It is drawn entirely in
text characters, and a person or an AI can steer it with slash commands.

![OLLIN demo](res/art/banner/ollin_demo.gif)

### The name

*Ollin* is the Nahuatl word for movement. I chose it because it names the
motion of the Earth and the cosmic cycles, and because it is the sign of the
Fifth Sun, Nahui Ollin. This project shows the Earth in motion, so no other
name fit as well. The motto on the title screen is "look down from above".

## The story

Around 2019 I started building my own version of the Bloomberg Terminal, to
help me navigate the financial markets and to teach myself C and C++ along
the way. It had one goal: make data easy to see and read, with less typing.

Anyone who has used a Bloomberg Terminal knows you have to type commands to
bring up each piece of content. Back then I made a bet that AI, or some advanced
UI system, would eventually be able to drive the display of data from
natural language, and I built towards that.

Now that AI is here, I can see the vision I was building towards. I believe
front ends will eventually be driven dynamically by AI, like storytelling.

Today I am giving away the map engine, for people to use and build upon.

## What is in this repo

This repo holds the front end only: the code that displays data on an ASCII
map of the Earth. It does not include the financial terminal or the C++ back
end.

I extracted these parts from my main project to open source them. Many of the
API features, and the more advanced things that need API calls, are not here.
Think of this as the skeleton of an interactive ASCII map.

## How it is built

OLLIN is written in Go. The UI started in C++, and I moved it to Go to take
advantage of some libraries I liked. It uses a small set of terminal libraries, mostly
from [Charm](https://charm.sh): Bubble Tea for the app loop, Bubbles for the
text input, and Lip Gloss for colours and text styles. Almost everything you
see on screen is custom code: the globe, the terrain view, the charts and the
renderer itself. There is no game engine, no graphics library and no map
library.

Because the API features stayed in my main project, the running app makes no
network calls. All of its data is compiled into the binary.

From 2019 until the end of 2022 I wrote the code myself. Once AI coding became
more robust, I started relying on it more, so much of this code is a mix of
my own work and AI fixes. AI also helped me a lot with extracting these files
from my old closed project into this new open source one.

I have not fully outsourced my work as a software engineer to AI. I am very
meticulous about my work, and I love obsessing over how things look and work.

## How an AI drives it

There is no AI model inside the app. All the intelligence sits outside it: an
AI agent in another terminal looks up data, writes files and chooses commands.

The agent talks to the app through a local Unix socket, using the same slash
commands a person types:

1. Start the app with `ollin -listen`. This opens a socket file in a folder
   only your user can open. It is not a network port, so nothing outside your
   machine can reach it.
2. The agent runs `ollin send "<command>"` to fire commands at once, or
   `ollin play "<command>"` to run them one at a time and wait for each to
   finish.
3. The command goes through the same dispatcher as typed input, and the reply
   comes back as plain text.

An agent cannot see the screen, so the `/look` command describes in words
what is showing, and `/agent` and `/help-tools` list the current commands.

The engine is powerful enough for the AI to lay out and build a story for you
to visualize. To set this up, see [Getting started](#getting-started).

OLLIN does not use MCP. MCP did not exist yet when I was building this, so I
went with my instincts and what worked, and the results have been great. The tools are each one name
with arguments, so an MCP server could be added later as a thin wrapper over
the same socket.

## Getting started

OLLIN is not packaged yet, so there is nothing to install with a package
manager. You build it from source, which takes about a minute.

### What you need

- Go 1.25 or newer
- `make` and `git`
- macOS or Linux (the AI link uses a Unix socket)
- A terminal with true colour and a large window. Bigger is better :) the globe
  is drawn in characters, so more rows and columns mean more detail.

### Build and run

```sh
git clone https://github.com/CruzCortes/OLLIN.git
cd OLLIN
make build        # builds ./bin/ollin
make run          # builds and starts the app
```

Press `Enter` on the title screen to take control. Arrow keys turn the globe,
`q` and `a` zoom, `/` opens the command input, `Tab` moves between the globe,
the settings and the input, and `Ctrl+C` quits.

### Use it with an AI agent

This takes two terminals, both opened in the OLLIN folder.

**Terminal 1: the app.** Start it in listening mode and leave it running.
This is the window you watch.

```sh
make listen       # same as ./bin/ollin -listen
```

**Terminal 2: the agent.** First check that the link works:

```sh
./bin/ollin send "/look"
```

You should get back a few lines of text describing what is on the globe.

Then start an AI coding tool in that same folder. Any CLI-based AI tool
works, as long as it can run shell commands. I use Claude Code, but you can
use whichever one you prefer. OLLIN does not depend on any of them: the agent
only needs to run `ollin send` and `ollin play`.

Tell it something like:

> OLLIN is running in another terminal. Run `./bin/ollin send "/agent"` to
> learn the commands and read `res/docs/commands/agent-commands.txt`. Then
> show me this year's largest earthquakes on the globe.

From there you ask questions in plain words. The agent looks up the data,
picks the commands, and the globe in terminal 1 moves.

Two commands do all the work:

```sh
# fire commands, get replies
./bin/ollin send "/tp=tokyo" "/look"

# one at a time, waiting for each
./bin/ollin play "/tp=tokyo" "/wait=3" "/look"
```

### Good to know

- The agent must run on the same machine and as the same user as the app.
- Start the app yourself. An agent cannot see your screen, so it should drive
  a running app and never launch one.
- If `send` says it cannot connect, the app is not running with `-listen`.
- To call it from any folder, put the binary on your path, for example
  `cp bin/ollin /usr/local/bin/`, and use `ollin` in place of `./bin/ollin`.
- `OLLIN_SOCKET=<path>` moves the socket file, if you want two copies running
  at once. Set it in both terminals.

## Command menu

The commands that you and the AI can run are described in plain text files
in `res/docs/commands`:

| File | What it covers |
|---|---|
| [commands.txt](res/docs/commands/commands.txt) | Every slash command |
| [agent-commands.txt](res/docs/commands/agent-commands.txt) | Driving OLLIN from an AI agent in another terminal |
| [look.txt](res/docs/commands/look.txt) | `/look`: what is showing, in words |
| [data.txt](res/docs/commands/data.txt) | `/data`: drawing your own data file, and its format |
| [focus.txt](res/docs/commands/focus.txt) | `/focus`: the close view of one place |
| [flights.txt](res/docs/commands/flights.txt) | Air traffic and `/flight` |
| [outbreak.txt](res/docs/commands/outbreak.txt) | `/destruction=virus` |

## License

Created by Gonzalo Cruz Cortes.

Copyright (C) 2026 Cruz Cortes LLC

OLLIN is free software: you can redistribute it and/or modify it under
the terms of the GNU Affero General Public License, version 3, as
published by the Free Software Foundation.

OLLIN is provided as is, WITHOUT ANY WARRANTY. Use it at your own risk. See
the [LICENSE](LICENSE) file.

## Data credits

OLLIN uses data from other organizations, under their own licenses. See
[DATA_LICENSES.md](DATA_LICENSES.md).

## Trademarks

The OLLIN name and logo are not covered by the code license. See
[TRADEMARKS.md](TRADEMARKS.md).

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).
