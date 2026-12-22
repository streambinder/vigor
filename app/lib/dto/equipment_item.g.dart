// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'equipment_item.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

EquipmentItem _$EquipmentItemFromJson(Map<String, dynamic> json) =>
    EquipmentItem(
      id: json['id'] as String? ?? '',
      isWeighted: json['is_weighted'] as bool,
      aliases: (json['aliases'] as List<dynamic>?)
          ?.map((e) => e as String)
          .toList(),
      names: (json['names'] as Map<String, dynamic>?)?.map(
        (k, e) => MapEntry(k, e as String),
      ),
      parent: json['parent'] as String?,
      dedicated: json['dedicated'] as bool?,
      loadable: json['loadable'] as bool?,
    );

Map<String, dynamic> _$EquipmentItemToJson(EquipmentItem instance) =>
    <String, dynamic>{
      'id': instance.id,
      'is_weighted': instance.isWeighted,
      'aliases': instance.aliases,
      'names': instance.names,
      'parent': instance.parent,
      'dedicated': instance.dedicated,
      'loadable': instance.loadable,
    };
