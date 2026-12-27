// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'put_plan_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PutPlanResponse _$PutPlanResponseFromJson(Map<String, dynamic> json) =>
    PutPlanResponse(
      message: json['message'] as String? ?? '',
      plan: Plan.fromJson(json['plan'] as Map<String, dynamic>),
    );

Map<String, dynamic> _$PutPlanResponseToJson(PutPlanResponse instance) =>
    <String, dynamic>{
      'message': instance.message,
      'plan': instance.plan.toJson(),
    };
