// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'put_scheda_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PutSchedaResponse _$PutSchedaResponseFromJson(Map<String, dynamic> json) =>
    PutSchedaResponse(
      message: json['message'] as String? ?? '',
      scheda: Scheda.fromJson(json['scheda'] as Map<String, dynamic>),
    );

Map<String, dynamic> _$PutSchedaResponseToJson(PutSchedaResponse instance) =>
    <String, dynamic>{
      'message': instance.message,
      'scheda': instance.scheda.toJson(),
    };
