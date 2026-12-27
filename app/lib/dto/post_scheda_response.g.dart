// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'post_scheda_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PostSchedaResponse _$PostSchedaResponseFromJson(Map<String, dynamic> json) =>
    PostSchedaResponse(
      message: json['message'] as String? ?? '',
      scheda: Scheda.fromJson(json['scheda'] as Map<String, dynamic>),
    );

Map<String, dynamic> _$PostSchedaResponseToJson(PostSchedaResponse instance) =>
    <String, dynamic>{
      'message': instance.message,
      'scheda': instance.scheda.toJson(),
    };
