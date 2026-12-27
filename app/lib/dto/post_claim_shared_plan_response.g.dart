// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'post_claim_shared_plan_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PostClaimSharedPlanResponse _$PostClaimSharedPlanResponseFromJson(
  Map<String, dynamic> json,
) => PostClaimSharedPlanResponse(
  plan: Plan.fromJson(json['plan'] as Map<String, dynamic>),
);

Map<String, dynamic> _$PostClaimSharedPlanResponseToJson(
  PostClaimSharedPlanResponse instance,
) => <String, dynamic>{'plan': instance.plan.toJson()};
