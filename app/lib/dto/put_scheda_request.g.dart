// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'put_scheda_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PutSchedaRequest _$PutSchedaRequestFromJson(Map<String, dynamic> json) =>
    PutSchedaRequest(
      name: json['name'] as String?,
      gymId: json['gym_id'] as String?,
      archived: json['archived'] as bool?,
      days: (json['days'] as List<dynamic>?)
          ?.map((e) => SchedaDay.fromJson(e as Map<String, dynamic>))
          .toList(),
    );

Map<String, dynamic> _$PutSchedaRequestToJson(PutSchedaRequest instance) =>
    <String, dynamic>{
      'name': instance.name,
      'gym_id': instance.gymId,
      'archived': instance.archived,
      'days': instance.days?.map((e) => e.toJson()).toList(),
    };
