// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'exercise_catalog_item.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ExerciseCatalogItem _$ExerciseCatalogItemFromJson(Map<String, dynamic> json) =>
    ExerciseCatalogItem(
      id: json['id'] as String? ?? '',
      name: json['name'] as String? ?? '',
      aliases: (json['aliases'] as List<dynamic>?)
          ?.map((e) => e as String)
          .toList(),
      equipment:
          (json['equipment'] as List<dynamic>?)
              ?.map((e) => e as String)
              .toList() ??
          [],
      primaryMuscles:
          (json['primary_muscles'] as List<dynamic>?)
              ?.map((e) => e as String)
              .toList() ??
          [],
      mode: json['mode'] as String? ?? '',
      type: json['type'] as String? ?? '',
      loadable: json['loadable'] as bool?,
    );

Map<String, dynamic> _$ExerciseCatalogItemToJson(
  ExerciseCatalogItem instance,
) => <String, dynamic>{
  'id': instance.id,
  'name': instance.name,
  'aliases': instance.aliases,
  'equipment': instance.equipment,
  'primary_muscles': instance.primaryMuscles,
  'mode': instance.mode,
  'type': instance.type,
  'loadable': instance.loadable,
};
