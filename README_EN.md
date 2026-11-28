# Jutland

[中文](./README.md)

**Jutland** is a 2D real-time naval strategy game implemented using the Golang game engine Ebiten.

> The project is currently being updated irregularly. A release will be released after it is completed. To experience it first, you need to prepare your own Golang development environment.

## How to Start

### Recommended devices

Currently, the screen compatibility has only been tested for 16" / 27" screens. It is recommended to use these two sizes of screens for experience :)

CPU / graphics card requirements are not very high, but too low will probably cause frame jams (because some optimizations are not done well at present orz)

### Game Guide

The mission select screen has three categories: Classic, Tutorial, and Test. New players should start with Tutorial and follow the on-screen key prompts to learn basic controls, formations, submarines, aerial scouting, and reinforcements. See [docs/tutorial/README.md](docs/tutorial/README.md) for the design and config notes.

### Hacker

What to do if the computer is too powerful?

1. <kbd>Ctrl</kbd> + <kbd>Shift</kbd> + <kbd>\`</kbd> to enter Terminal
2. `help` to view cheats, input & <kbd>Enter</kbd> to teach TA how to behave

Yes, this game has built-in plug-ins :D

## Special Notice

This project is for educational purposes only and must not be used for any commercial purposes!

The map materials are sourced from the single-player game "Attack On Pearl Harbor" (2008).

The sound materials are sourced from the single-player game "Kurogane No Houkou 3" (2004).

The battleship images are sourced from [Tzoli](https://www.deviantart.com/tzoli/gallery), [midnike](https://www.deviantart.com/midnike/gallery), [shipbucket](https://www.deviantart.com/shipbucket/gallery), [pinterest](https://jp.pinterest.com/FCZ_NN/pins/), [bilibili](https://space.bilibili.com/650338906), and others.

If any of the above materials infringe upon your rights, please contact me for removal. Thank you very much!

## Development Guide

### Dependencies

- make
- go 1.22 (CGO required)

### Startup Command

```shell
make build && ./jutland
```

## References

- [Ebiten Engine](https://ebitengine.org/)
