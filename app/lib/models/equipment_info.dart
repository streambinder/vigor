/// lightweight equipment item from the /equipment API
class EquipmentInfo {
  final String id;
  final bool isWeighted;
  final List<String> aliases;

  /// structured ten-language names from the catalog data (cycle 029)
  final Map<String, String> names;

  /// generic parent id for a dedicated machine, empty otherwise
  final String parent;
  final bool dedicated;
  final bool loadable;

  const EquipmentInfo({
    required this.id,
    required this.isWeighted,
    this.aliases = const [],
    this.names = const {},
    this.parent = '',
    this.dedicated = false,
    this.loadable = false,
  });

  factory EquipmentInfo.fromJson(Map<String, dynamic> json) => EquipmentInfo(
    id: json['id'] as String,
    isWeighted: json['is_weighted'] as bool? ?? false,
    aliases: (json['aliases'] as List<dynamic>?)?.cast<String>() ?? const [],
    names:
        (json['names'] as Map<String, dynamic>?)?.map(
          (key, value) => MapEntry(key, value as String),
        ) ??
        const {},
    parent: json['parent'] as String? ?? '',
    dedicated: json['dedicated'] as bool? ?? false,
    loadable: json['loadable'] as bool? ?? false,
  );

  /// label in [language] from the catalog names, English fallback
  String? labelFor(String language) => names[language] ?? names['en'];
}
