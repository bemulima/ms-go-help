package authority

import(
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bemulima/ms-go-help/internal/domain"
)

type Client struct{
	authOrigin,rbacOrigin,token string
	http *http.Client
}
type Session struct {
	Principal domain.Principal
	Role string
	permissions map[string]bool
}

func validOrigin(v string)bool{
	u,e:=url.Parse(v);return e==nil&&u.Hostname()!=""&&(u.Scheme=="http"||u.Scheme=="https")&&u.User==nil&&u.RawQuery==""&&u.Fragment==""&&!u.ForceQuery&&(u.Path==""||u.Path=="/")
}
func ValidToken(v string)bool{
	if len(v)<32||len(v)>4096||strings.IndexFunc(v,func(r rune)bool{return r<33||r>126||r==','})>=0{return false}
	for _,s:=range []string{"placeholder","change-me","replace-me","example","${"}{if strings.Contains(strings.ToLower(v),s){return false}}
	return true
}
func New(authOrigin,rbacOrigin,token string)(*Client,error){
	if !validOrigin(authOrigin)||!validOrigin(rbacOrigin)||!ValidToken(token){return nil,errors.New("invalid help authority configuration")}
	tr:=http.DefaultTransport.(*http.Transport).Clone();tr.Proxy=nil
	return &Client{authOrigin:strings.TrimSuffix(authOrigin,"/"),rbacOrigin:strings.TrimSuffix(rbacOrigin,"/"),token:token,http:&http.Client{Transport:tr,Timeout:5*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}

func (c *Client) Verify(ctx context.Context,bearer string)(Session,error){
	if c==nil{return Session{},domain.ErrUnavailable}
	if len(bearer)<1||len(bearer)>8192||strings.IndexFunc(bearer,func(r rune)bool{return r<=32||r>126||r==','})>=0{return Session{},domain.ErrForbidden}
	body,_:=json.Marshal(map[string]string{"token":bearer})
	req,err:=http.NewRequestWithContext(ctx,"POST",c.authOrigin+"/api/v1/auth/verify",bytes.NewReader(body));if err!=nil{return Session{},domain.ErrUnavailable}
	req.Header.Set("Content-Type","application/json")
	var v struct{UserID string `json:"user_id"`;Claims struct{Subject string `json:"sub"`;Type string `json:"typ"`;Session string `json:"sid"`} `json:"claims"`}
	if err=c.do(req,&v);err!=nil{return Session{},err}
	if !domain.ValidID(v.UserID)||v.Claims.Subject!=v.UserID||v.Claims.Type!="access"||v.Claims.Session==""{return Session{},domain.ErrForbidden}
	req,err=http.NewRequestWithContext(ctx,"GET",c.rbacOrigin+"/private/help/v1/principals/"+v.UserID+"/access",nil);if err!=nil{return Session{},domain.ErrUnavailable}
	req.Header.Set("X-Internal-Token",c.token);req.Header.Set("X-Service-Name","ms-go-help")
	var access struct{SchemaVersion string `json:"schema_version"`;Subject string `json:"subject"`;Role string `json:"role"`;Permissions []string `json:"permissions"`}
	if err=c.do(req,&access);err!=nil{return Session{},err}
	if access.SchemaVersion!="rbac.help-access.v1"||access.Subject!=v.UserID||len(access.Permissions)>32{return Session{},domain.ErrUnavailable}
	switch access.Role{case "", "admin","moderator","teacher","student","student_pro","user":
	default:return Session{},domain.ErrUnavailable}
	s:=Session{Principal:domain.Principal{ID:v.UserID},Role:access.Role,permissions:map[string]bool{}}
	for _,p:=range access.Permissions{if !domain.ValidCode(p)||s.permissions[p]||!strings.HasPrefix(p,"help.")&&!strings.HasPrefix(p,"mcp.help."){return Session{},domain.ErrUnavailable};s.permissions[p]=true}
	if s.Role==""&&len(s.permissions)>0{return Session{},domain.ErrUnavailable}
	return s,nil
}
func(c *Client)do(req *http.Request,out any)error{
	res,err:=c.http.Do(req);if err!=nil{return domain.ErrUnavailable};defer res.Body.Close()
	if res.StatusCode==401||res.StatusCode==403{return domain.ErrForbidden}
	if res.StatusCode!=200{return domain.ErrUnavailable}
	b,err:=io.ReadAll(io.LimitReader(res.Body,64<<10+1))
	if err!=nil||len(b)>64<<10||json.Unmarshal(b,out)!=nil{return domain.ErrUnavailable}
	return nil
}
func(s Session) Require(_ context.Context,p domain.Principal,permission string)error{
	if p.ID==""||p.ID!=s.Principal.ID||!s.permissions[permission]{return domain.ErrForbidden}
	return nil
}
// A request without the relevant read permission can still see public
// material, but is never admitted to a restricted role projection.
func(s Session) Scope(required string)domain.AccessScope{
	if !s.permissions[required]||s.Role==""{return domain.AccessScope{}}
	out:=domain.AccessScope{Subject:s.Principal.ID,Roles:[]string{s.Role}}
	for p:=range s.permissions{out.Facts=append(out.Facts,domain.Condition{Type:"PERMISSION",Value:p})}
	return out
}
