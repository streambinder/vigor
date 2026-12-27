// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'post_plan_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PostPlanRequest _$PostPlanRequestFromJson(Map<String, dynamic> json) =>
    PostPlanRequest(
      name: json['name'] as String? ?? '',
      days:
          (json['days'] as List<dynamic>?)
              ?.map((e) => PlanDay.fromJson(e as Map<String, dynamic>))
              .toList() ??
          [],
    );

Map<String, dynamic> _$PostPlanRequestToJson(PostPlanRequest instance) =>
    <String, dynamic>{
      'name': instance.name,
      'days': instance.days.map((e) => e.toJson()).toList(),
    };
