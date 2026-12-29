# Copyright 2026 The GameSeal Authors
# SPDX-License-Identifier: Apache-2.0
@tool
extends EditorPlugin

var _export_plugin: _GameSealExportPlugin


func _enter_tree() -> void:
	_export_plugin = _GameSealExportPlugin.new()
	add_export_plugin(_export_plugin)


func _exit_tree() -> void:
	if _export_plugin != null:
		remove_export_plugin(_export_plugin)
		_export_plugin = null


class _GameSealExportPlugin extends EditorExportPlugin:
	func _get_name() -> String:
		return "GameSeal"

	func _export_begin(_features: PackedStringArray, _is_debug: bool, _path: String, _flags: int) -> void:
		var root := ProjectSettings.globalize_path("res://")
		if not FileAccess.file_exists(root.path_join("gameseal.yaml")):
			return
		var bin := OS.get_environment("GAMESEAL_BIN")
		if bin.is_empty():
			bin = "gameseal"
		var out := []
		var code := OS.execute(bin, ["-C", root, "stage", "apply", "--json"], out, true)
		if code != 0:
			push_error("[GameSeal] stage apply failed (exit=%d): %s" % [code, "\n".join(out)])
			OS.execute(bin, ["-C", root, "stage", "restore", "--json"], out, true)

	func _export_end() -> void:
		var root := ProjectSettings.globalize_path("res://")
		if not FileAccess.file_exists(root.path_join("gameseal.yaml")):
			return
		var bin := OS.get_environment("GAMESEAL_BIN")
		if bin.is_empty():
			bin = "gameseal"
		var out := []
		var code := OS.execute(bin, ["-C", root, "stage", "restore", "--json"], out, true)
		if code != 0:
			push_warning("[GameSeal] stage restore returned exit=%d: %s" % [code, "\n".join(out)])
