#!/usr/bin/python3
"""Pause the active MPRIS player on a confirmed AKG N9 USB wear event."""
import fcntl
import logging
import os
import socket
import signal
import subprocess
import sys
from pathlib import Path

import dbus

PLAYER = "org.mpris.MediaPlayer2.Player"
MPRIS_PATH = "/org/mpris/MediaPlayer2"


def player_state(bus, owner):
    player = bus.get_object(owner, MPRIS_PATH, introspect=False)
    state = dbus.Interface(player, dbus.PROPERTIES_IFACE).GetAll(PLAYER, timeout=1.5)
    meta = state.get("Metadata", {})
    track = tuple(str(meta.get(key, "")) for key in
                  ("mpris:trackid", "xesam:url", "xesam:title", "xesam:artist"))
    return dbus.Interface(player, PLAYER), state, track


class WearPlayback:
    def __init__(self, bus):
        self.bus = bus
        self.paused = []
        self.last_event = None

    def handle(self, event):
        if event == self.last_event:
            return
        self.last_event = event
        logging.info("AKG %s", event)
        if event == "on-head":
            paused, self.paused = self.paused, []
            for owner, track in paused:
                try:
                    player, state, current = player_state(self.bus, owner)
                    if state["PlaybackStatus"] == "Paused" and track == current and state.get("CanPlay"):
                        player.Play(timeout=1.5)
                        logging.info("Resumed playback")
                except dbus.DBusException as error:
                    logging.info("Player unavailable: %s", error.get_dbus_name())
            return

        self.paused = []
        seen = set()
        for name in self.bus.list_names():
            if not name.startswith("org.mpris.MediaPlayer2."):
                continue
            try:
                owner = str(self.bus.get_name_owner(name))
                if owner in seen:
                    continue
                seen.add(owner)
                player, state, track = player_state(self.bus, owner)
                if state["PlaybackStatus"] == "Playing" and state.get("CanPause"):
                    player.Pause(timeout=1.5)
                    if any(track):
                        self.paused.append((owner, track))
                    logging.info("Paused playback")
            except dbus.DBusException as error:
                logging.info("Player unavailable: %s", error.get_dbus_name())


def main():
    logging.basicConfig(level=logging.INFO, format="%(message)s")
    path = Path(os.environ["XDG_RUNTIME_DIR"]) / "n9ctrl-wear.sock"
    media = WearPlayback(dbus.SessionBus())
    with path.with_suffix(".lock").open("a") as lock, socket.socket(socket.AF_UNIX, socket.SOCK_DGRAM) as events:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise SystemExit("Another N9Ctrl wear listener is already running")
        path.unlink(missing_ok=True)
        events.bind(str(path))
        events.settimeout(2)
        listener = subprocess.Popen([sys.argv[1], "listen-wear"])
        try:
            while listener.poll() is None:
                try:
                    event = events.recv(32)
                except socket.timeout:
                    continue
                if event in (b"off-head", b"on-head"):
                    media.handle(event.decode("ascii"))
            raise RuntimeError("N9Ctrl USB listener stopped")
        finally:
            listener.terminate()
            listener.wait(timeout=5)
            path.unlink(missing_ok=True)


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(0))
    main()
