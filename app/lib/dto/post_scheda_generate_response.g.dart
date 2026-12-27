// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'post_scheda_generate_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PostSchedaGenerateResponse _$PostSchedaGenerateResponseFromJson(
  Map<String, dynamic> json,
) => PostSchedaGenerateResponse(
  training: json['training'] == null
      ? null
      : Training.fromJson(json['training'] as Map<String, dynamic>),
  postpone: json['postpone'] == null
      ? null
      : SchedaPostpone.fromJson(json['postpone'] as Map<String, dynamic>),
);

Map<String, dynamic> _$PostSchedaGenerateResponseToJson(
  PostSchedaGenerateResponse instance,
) => <String, dynamic>{
  'training': instance.training?.toJson(),
  'postpone': instance.postpone?.toJson(),
};
