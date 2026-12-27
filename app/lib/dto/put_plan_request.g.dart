// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'put_plan_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PutPlanRequest _$PutPlanRequestFromJson(Map<String, dynamic> json) =>
    PutPlanRequest(
      name: json['name'] as String?,
      archived: json['archived'] as bool?,
      days: (json['days'] as List<dynamic>?)
          ?.map((e) => PlanDay.fromJson(e as Map<String, dynamic>))
          .toList(),
    );

Map<String, dynamic> _$PutPlanRequestToJson(PutPlanRequest instance) =>
    <String, dynamic>{
      'name': instance.name,
      'archived': instance.archived,
      'days': instance.days?.map((e) => e.toJson()).toList(),
    };
