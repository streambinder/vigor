// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'get_schede_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

GetSchedeResponse _$GetSchedeResponseFromJson(Map<String, dynamic> json) =>
    GetSchedeResponse(
      schede:
          (json['schede'] as List<dynamic>?)
              ?.map((e) => Scheda.fromJson(e as Map<String, dynamic>))
              .toList() ??
          [],
    );

Map<String, dynamic> _$GetSchedeResponseToJson(GetSchedeResponse instance) =>
    <String, dynamic>{
      'schede': instance.schede.map((e) => e.toJson()).toList(),
    };
