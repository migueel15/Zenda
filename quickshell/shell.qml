//@ pragma UseQApplication
//@ pragma RespectSystemStyle
//@ pragma DefaultEnv QT_QPA_PLATFORMTHEME=qt6ct
// One render thread and GL context for every window instead of one per window.
// Set QSG_RENDER_LOOP=threaded in the environment to go back.
//@ pragma DefaultEnv QSG_RENDER_LOOP=basic
import Quickshell
import QtQuick
import QtQuick.Controls.Material

import qs.modules.bars
import qs.common.components
import qs.modules.panels
import qs.modules.panels.Settings

import Quickshell.Wayland

import qs.modules.themes
import qs.modules.wallpaper
import qs.services
import qs.modules.stt
import qs.modules.screenshot
import qs.modules.lock
import qs.modules.pinstack
import qs.common

ShellRoot {
	id: root

	// IPC endpoints must exist even before their first view is constructed.
	readonly property var launcherService: LauncherService
	readonly property var quickPrompt: QuickPrompt
	readonly property var micPriority: MicPriority
	readonly property var pinStack: PinStack
	Component.onCompleted: ZendaTheme.start()

	Material.theme: Material.Dark
	Material.accent: Material.Purple

	TopBar {
		id: topBar
		panelController: panelCtrl
	}

	// After the bar, so the frame strips are placed below it.
	ScreenFrame {}

	VolumeOSD {}
	BrightnessOSD {}
	MediaKeys {}

	SttDock {}
	PinStackPanel {}
	LockScreen {}
	ScreenshotLayer {}
	DisplayConfirmDialog {}
	LazyLoader {
		active: Bluetooth.pairingPrompt !== null
		BluetoothPairDialog {}
	}
	SettingsWindow {}

	Variants {
		id: panelCtrl
		model: Quickshell.screens

		// Created when a panel opens and destroyed once every panel has folded
		// back without a draft, so an idle monitor keeps no full-screen layer.
		LazyLoader {
			id: overlayLoader
			required property var modelData
			active: OverlayService.currentPanel !== "" || Debug.enabled || (item?.keepLoaded ?? false)
			OverlayLayer { modelData: overlayLoader.modelData }
		}
	}

	WallpaperLayer {}

	Variants {
		model: Quickshell.screens

		LazyLoader {
			id: wallpaperPickerLoader
			required property var modelData
			active: ((WallpaperService.pickerScreen === modelData.name
				|| (WallpaperService.pickerScreen === "" && modelData === Quickshell.screens[0]))
				&& WallpaperService.pickerOpen) || (item?.visible ?? false)
				|| (item?.retainWhenHidden ?? false)
			WallpaperPicker { modelData: wallpaperPickerLoader.modelData }
		}
	}

	Loader {
		active: true
		source: Qt.resolvedUrl("modules/panels/notifications/notification-popup.qml")
	}

	// Loaded by path so a Quickshell without polkit support only loses this dialog.
	Loader {
		active: true
		source: Qt.resolvedUrl("modules/polkit/polkit-dialog.qml")
	}

	LazyLoader { active: Debug.enabled; DebugLayer {} }
	LazyLoader { active: Debug.enabled && Debug.panel === "themes"; ThemePickerDebug {} }
	}
