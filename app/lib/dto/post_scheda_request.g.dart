// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'post_scheda_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PostSchedaRequest _$PostSchedaRequestFromJson(Map<String, dynamic> json) =>
    PostSchedaRequest(
      name: json['name'] as String? ?? '',
      gymId: json['gym_id'] as String? ?? '',
      days:
          (json['days'] as List<dynamic>?)
              ?.map((e) => SchedaDay.fromJson(e as Map<String, dynamic>))
              .toList() ??
          [],
    );

Map<String, dynamic> _$PostSchedaRequestToJson(PostSchedaRequest instance) =>
    <String, dynamic>{
      'name': instance.name,
      'gym_id': instance.gymId,
      'days': instance.days.map((e) => e.toJson()).toList(),
    };
