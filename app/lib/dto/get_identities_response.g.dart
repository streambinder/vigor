// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'get_identities_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

GetIdentitiesResponse _$GetIdentitiesResponseFromJson(
  Map<String, dynamic> json,
) => GetIdentitiesResponse(
  identities:
      (json['identities'] as List<dynamic>?)
          ?.map((e) => IdentityInfo.fromJson(e as Map<String, dynamic>))
          .toList() ??
      [],
);

Map<String, dynamic> _$GetIdentitiesResponseToJson(
  GetIdentitiesResponse instance,
) => <String, dynamic>{
  'identities': instance.identities.map((e) => e.toJson()).toList(),
};
