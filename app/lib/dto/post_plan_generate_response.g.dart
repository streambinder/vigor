// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'post_plan_generate_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PostPlanGenerateResponse _$PostPlanGenerateResponseFromJson(
  Map<String, dynamic> json,
) => PostPlanGenerateResponse(
  training: json['training'] == null
      ? null
      : Training.fromJson(json['training'] as Map<String, dynamic>),
  postpone: json['postpone'] == null
      ? null
      : PlanPostpone.fromJson(json['postpone'] as Map<String, dynamic>),
);

Map<String, dynamic> _$PostPlanGenerateResponseToJson(
  PostPlanGenerateResponse instance,
) => <String, dynamic>{
  'training': instance.training?.toJson(),
  'postpone': instance.postpone?.toJson(),
};
