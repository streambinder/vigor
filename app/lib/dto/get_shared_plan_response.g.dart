// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'get_shared_plan_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

GetSharedPlanResponse _$GetSharedPlanResponseFromJson(
  Map<String, dynamic> json,
) => GetSharedPlanResponse(
  plan: SharedPlan.fromJson(json['plan'] as Map<String, dynamic>),
);

Map<String, dynamic> _$GetSharedPlanResponseToJson(
  GetSharedPlanResponse instance,
) => <String, dynamic>{'plan': instance.plan.toJson()};
