// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'post_plan_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PostPlanResponse _$PostPlanResponseFromJson(Map<String, dynamic> json) =>
    PostPlanResponse(
      message: json['message'] as String? ?? '',
      plan: Plan.fromJson(json['plan'] as Map<String, dynamic>),
    );

Map<String, dynamic> _$PostPlanResponseToJson(PostPlanResponse instance) =>
    <String, dynamic>{
      'message': instance.message,
      'plan': instance.plan.toJson(),
    };
