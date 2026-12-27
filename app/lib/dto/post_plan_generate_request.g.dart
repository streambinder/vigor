// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'post_plan_generate_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PostPlanGenerateRequest _$PostPlanGenerateRequestFromJson(
  Map<String, dynamic> json,
) => PostPlanGenerateRequest(
  dayId: json['day_id'] as String?,
  gymId: json['gym_id'] as String?,
);

Map<String, dynamic> _$PostPlanGenerateRequestToJson(
  PostPlanGenerateRequest instance,
) => <String, dynamic>{'day_id': instance.dayId, 'gym_id': instance.gymId};
