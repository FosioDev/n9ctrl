import unittest
from unittest.mock import Mock, patch

from wear_media import WearPlayback


class WearPlaybackTest(unittest.TestCase):
    def setUp(self):
        bus = Mock()
        bus.list_names.return_value = ["org.mpris.MediaPlayer2.active", "org.mpris.MediaPlayer2.idle"]
        bus.get_name_owner.side_effect = lambda name: name.rsplit(".", 1)[1]
        self.media = WearPlayback(bus)
        self.active = Mock()
        self.idle = Mock()
        self.track = ("first",)
        self.status = "Playing"

        def state(_bus, owner):
            if owner == "active":
                return self.active, {"PlaybackStatus": self.status, "CanPlay": True, "CanPause": True}, self.track
            return self.idle, {"PlaybackStatus": "Paused", "CanPlay": True, "CanPause": True}, ("idle",)

        lookup = patch("wear_media.player_state", side_effect=state)
        lookup.start()
        self.addCleanup(lookup.stop)

    def test_only_resumes_playback_it_paused(self):
        self.media.handle("on-head")
        self.active.Play.assert_not_called()
        self.media.handle("off-head")
        self.media.handle("off-head")
        self.active.Pause.assert_called_once()
        self.status = "Paused"
        self.media.handle("on-head")
        self.media.handle("on-head")
        self.active.Play.assert_called_once()
        self.idle.Pause.assert_not_called()
        self.idle.Play.assert_not_called()

    def test_changed_track_stays_paused(self):
        self.media.handle("off-head")
        self.track = ("second",)
        self.status = "Paused"
        self.media.handle("on-head")
        self.active.Play.assert_not_called()

    def test_missing_track_identity_stays_paused(self):
        self.track = ("", "", "", "")
        self.media.handle("off-head")
        self.active.Pause.assert_called_once()
        self.status = "Paused"
        self.media.handle("on-head")
        self.active.Play.assert_not_called()
